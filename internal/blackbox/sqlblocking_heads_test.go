package blackbox

import (
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

func TestBL1175HeadBlockersOverAWindow(t *testing.T) {
	t0 := time.Date(2026, 11, 3, 6, 0, 0, 0, time.UTC)
	at := func(min int, rows ...bbsql.ChainRow) SQLSample {
		return SQLSample{Kind: "blocking", T: t0.Add(time.Duration(min) * time.Minute), Blocking: rows}
	}
	row := func(spid, head, depth uint32, wait uint64) bbsql.ChainRow {
		r := bbsql.ChainRow{Depth: depth, Head: head}
		r.SPID, r.Blocker, r.WaitMs = spid, head, wait
		return r
	}
	got, state := SQLHeadBlockers([]SQLSample{
		at(2, row(61, 55, 1, 9000)),
		at(1, row(61, 55, 1, 1000), row(62, 55, 2, 500), row(70, 80, 1, 20000)),
		at(3),
	})
	want := SQLHeadBlocker{Session: 55, Blocked: 2, MaxDepth: 2, MaxWaitMs: 9000, Readings: 2, FirstSeen: t0.Add(time.Minute), LastSeen: t0.Add(2 * time.Minute)}
	if state != SQLHeadsRows || len(got) != 2 || got[0] != want || got[1].Session != 80 {
		t.Fatalf("state %q rows %+v", state, got)
	}

	cut := at(1, row(61, 55, 1, 1000))
	cut.Truncated = true
	cycle := row(61, 62, 0, 10)
	cycle.Cycle = true
	for name, tc := range map[string]struct {
		in    []SQLSample
		state string
		rows  int
	}{
		"nothing read":    {nil, SQLHeadsNotRecorded, 0},
		"nobody blocked":  {[]SQLSample{at(1)}, SQLHeadsNone, 0},
		"only cut":        {[]SQLSample{cut}, SQLHeadsNoHead, 0},
		"only a loop":     {[]SQLSample{at(1, cycle)}, SQLHeadsNoHead, 0},
		"rows and a cut":  {[]SQLSample{at(2, row(61, 55, 1, 1)), cut}, SQLHeadsCut, 1},
		"other kind only": {[]SQLSample{{Kind: "locks"}}, SQLHeadsNotRecorded, 0},
	} {
		got, state := SQLHeadBlockers(tc.in)
		if state != tc.state || len(got) != tc.rows {
			t.Errorf("%s: state %q, %d rows", name, state, len(got))
		}
	}
}
