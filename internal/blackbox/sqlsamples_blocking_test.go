package blackbox

import (
	"testing"

	"api-audit-explorer/internal/bbsql"
)

// sqlsamples_blocking_test.go: bb:blocking (BL-1172) is read back with its chain enrichment (depth, head, cycle) added at READ time
// by bbsql.ChainDepth; the writer never stores it. extraPayloads() (sqlsamples_extras_test.go) cannot cover "blocking" the way it
// covers the other extras, because the writer's payload ([]bbsql.Blocking) and the reader's field (SQLSample.Blocking,
// []bbsql.ChainRow) are different shapes on purpose, so "blocking" is named in that test's exemption list and gets its own
// round-trip test here instead.

func TestDecodeSQLLineBlockingAddsChainAtReadTime(t *testing.T) {
	written := []bbsql.Blocking{
		{SPID: 30, Blocker: 20, WaitType: "LCK_M_X", WaitMs: 500, Class: "KEY"},
		{SPID: 20, Blocker: 10, WaitType: "LCK_M_S", WaitMs: 200, Class: "PAGE"},
	}
	s, res := decodeSQLLine([]byte(writerLine(t, "blocking", written, false)))
	if res != sqlLineOK || s.Kind != "blocking" {
		t.Fatalf("decode = %v %+v", res, s)
	}
	if len(s.Blocking) != 2 {
		t.Fatalf("got %d rows, want 2", len(s.Blocking))
	}
	byS := map[uint32]bbsql.ChainRow{}
	for _, r := range s.Blocking {
		byS[r.SPID] = r
	}
	if r := byS[20]; r.Depth != 1 || r.Head != 10 || r.Cycle {
		t.Errorf("session 20 chain = %+v, want depth 1 head 10", r)
	}
	if r := byS[30]; r.Depth != 2 || r.Head != 10 || r.Cycle {
		t.Errorf("session 30 chain = %+v, want depth 2 head 10", r)
	}
}

func TestDecodeSQLLineBlockingRefusesBadShapes(t *testing.T) {
	head := `{"v":1,"t":"2026-11-23T10:05:00Z","kind":"blocking","rows":`
	bad := map[string]string{
		"session out of range": head + `[{"bkSpid":0,"bkBlocker":10,"bkWaitType":"LCK_M_X","bkWaitMs":1,"bkClass":"KEY"}]}`,
		"self block":           head + `[{"bkSpid":10,"bkBlocker":10,"bkWaitType":"LCK_M_X","bkWaitMs":1,"bkClass":"KEY"}]}`,
		"bad class":            head + `[{"bkSpid":10,"bkBlocker":20,"bkWaitType":"LCK_M_X","bkWaitMs":1,"bkClass":"NOPE"}]}`,
		"missing wait type":    head + `[{"bkSpid":10,"bkBlocker":20,"bkWaitMs":1,"bkClass":"KEY"}]}`,
		"unknown field":        head + `[{"bkSpid":10,"bkBlocker":20,"bkWaitType":"LCK_M_X","bkWaitMs":1,"bkClass":"KEY","sessionId":10}]}`,
		"null required field":  head + `[{"bkSpid":10,"bkBlocker":20,"bkWaitType":null,"bkWaitMs":1,"bkClass":"KEY"}]}`,
	}
	for name, line := range bad {
		t.Run(name, func(t *testing.T) {
			if _, res := decodeSQLLine([]byte(line)); res == sqlLineOK {
				t.Errorf("accepted: %s", line)
			}
		})
	}
}

// A line of exactly the row cap, with the writer's own truncated flag set, is read back whole: the reader never re-truncates (that
// already happened when the writer wrote it) and just carries the flag through.
func TestDecodeSQLLineBlockingPreservesTruncatedFlag(t *testing.T) {
	rows := make([]bbsql.Blocking, bbsql.CapBlocking)
	for i := range rows {
		rows[i] = bbsql.Blocking{SPID: uint32(i + 100), Blocker: 10, WaitType: "LCK_M_X", WaitMs: 1, Class: "KEY"} //nolint:gosec // tiny test ids
	}
	s, res := decodeSQLLine([]byte(writerLine(t, "blocking", rows, true)))
	if res != sqlLineOK || !s.Truncated {
		t.Fatalf("res=%v truncated=%v, want ok,true", res, s.Truncated)
	}
	if len(s.Blocking) != bbsql.CapBlocking {
		t.Errorf("kept %d rows, want %d", len(s.Blocking), bbsql.CapBlocking)
	}
}

// A line with MORE rows than the cap is never something the real writer could have produced (it truncates to the cap before
// writing), so the reader refuses it outright instead of silently re-truncating a tampered or damaged line.
func TestDecodeSQLLineBlockingOverCapIsRefused(t *testing.T) {
	over := make([]bbsql.Blocking, bbsql.CapBlocking+1)
	for i := range over {
		over[i] = bbsql.Blocking{SPID: uint32(i + 100), Blocker: 10, WaitType: "LCK_M_X", WaitMs: 1, Class: "KEY"} //nolint:gosec // tiny test ids
	}
	if _, res := decodeSQLLine([]byte(writerLine(t, "blocking", over, true))); res == sqlLineOK {
		t.Error("a line with more rows than the cap was accepted")
	}
}
