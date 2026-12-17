package coverage

import (
	"strings"
	"testing"
	"time"
)

func TestBL1005JudgeTable(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	at := func(s int) *time.Time { v := now.Add(-time.Duration(s) * time.Second); return &v }
	cases := []struct {
		name, typ, sql string
		hb, last       *time.Time
		trunc          bool
		pull           *time.Time
		want           Status
	}{
		{"fresh", TypeHost, "", at(0), at(0), false, nil, Recording}, {"300", TypeHost, "", at(300), at(300), false, nil, Recording}, {"301", TypeHost, "", at(301), at(301), false, nil, Stopped}, {"600", TypeHost, "", at(600), at(600), false, nil, Stopped},
		{"sparse fresh", TypeEvents, "", at(0), at(10), false, nil, Recording}, {"sparse old", TypeEvents, "", at(0), at(301), false, nil, Quiet}, {"sparse none", TypeEvents, "", at(0), nil, false, nil, Quiet},
		{"steady 301", TypeSQL, "", at(0), at(301), false, nil, Behind}, {"steady 300", TypeSQL, "", at(0), at(300), false, nil, Recording}, {"none", TypeSQL, "", at(0), nil, false, nil, NotRecorded}, {"cut", TypeSQL, "", at(0), nil, true, nil, CannotTell},
		{"future", TypeSQL, "", at(-400), at(-500), false, nil, Recording}, {"copy fresh", TypeHost, "", at(21600), at(21600), false, at(21480), Recording}, {"copy stopped", TypeHost, "", at(21600), at(21600), false, at(20400), Stopped},
		{"stopped rights", TypeSQL, "too-many-rights", at(600), nil, false, nil, Stopped}, {"stopped installed", TypeSQL, "not-installed", at(600), nil, false, nil, Stopped}, {"ready behind", TypeSQL, "ready", at(0), at(400), false, nil, Behind}, {"cut stopped", TypeSQL, "", at(600), nil, true, nil, Stopped},
		{"no heartbeat", TypeSQL, "", nil, nil, false, nil, NotRecorded}, {"unreported", TypeSQL, "not-reported", at(0), nil, false, nil, CannotTell}, {"denied", TypeSQL, "denied", at(0), at(0), false, nil, NotAllowed}, {"not installed", TypeSQL, "not-installed", at(0), nil, false, nil, NotRecorded}, {"not recording", TypeSQL, "not-recording", at(0), nil, false, nil, NotRecorded}, {"cut no heartbeat", TypeSQL, "", nil, nil, true, nil, CannotTell}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := Judge(Input{Type: c.typ, Now: now, Heartbeat: c.hb, Last: c.last, Truncated: c.trunc, PulledThrough: c.pull, SQLVerdict: c.sql})
			if v.Status != c.want {
				t.Fatalf("got %s want %s", v.Status, c.want)
			}
			if v.Say == "" || len(v.Say) > 160 || strings.Contains(strings.ToLower(v.Say), "stale") {
				t.Fatal(v.Say)
			}
		})
	}
	v := Judge(Input{Type: TypeHost, Now: now, LastSample: at(0), Last: at(0)})
	if v.Status != Recording {
		t.Fatal(v)
	}
}
func TestBL1005ClockAheadFlag(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		s    int
		want bool
	}{{0, false}, {300, false}, {301, true}} {
		if ClockAhead(now.Add(time.Duration(c.s)*time.Second), now) != c.want {
			t.Fatal(c)
		}
	}
}
func TestBL1005PulledCopyJudge(t *testing.T) {
	now := time.Now()
	hb := now.Add(-6 * time.Hour)
	p := hb.Add(2 * time.Minute)
	if Judge(Input{Type: TypeHost, Now: now, Heartbeat: &hb, Last: &hb, PulledThrough: &p}).Status != Recording {
		t.Fatal("copy")
	}
}

func TestBL1005RowVerdict(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	fresh, old := now.Add(-10*time.Second), now.Add(-20*time.Minute)
	for _, c := range []struct {
		name string
		typ  string
		last *time.Time
		sql  string
		want Status
	}{
		{"quiet sql is not behind", TypeSQL, &old, "ready", Quiet},
		{"no sql record is not quiet", TypeSQL, nil, "ready", NotRecorded},
		{"sql refused", TypeSQL, &old, "needs-grant", NotAllowed},
		{"idle iis log", TypeIISLog, &old, "", Quiet},
		{"no events", TypeEvents, nil, "", Quiet},
		{"programs stopped arriving", TypeProcesses, &old, "", Behind},
		{"queue never recorded", TypeQueue, nil, "", NotRecorded},
	} {
		v := RowVerdict(Input{Type: c.typ, Last: c.last, Heartbeat: &fresh, Now: now, SQLVerdict: c.sql})
		if v.Status != c.want {
			t.Errorf("%s: %s, want %s", c.name, v.Status, c.want)
		}
		if (v.BehindHostSeconds != nil) != (c.want == Behind) {
			t.Errorf("%s: behindHostSeconds %v", c.name, v.BehindHostSeconds)
		}
	}
}
