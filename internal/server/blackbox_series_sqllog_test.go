package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// R-03: error 823 and backup message 18264 in one sample (one bucket) used to come back as sqlLog.MSSQLSERVER.number =
// 9543.5 with a count of 1. The number is an identity: one line per kind and number, counts summed per bucket, and no
// line whose value is an error or message number, severity, state, database id or slow I/O limit.
func TestSeriesSQLLogCountsPerNumberSummed(t *testing.T) {
	start := time.Unix(3600, 0).UTC()
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	lines := []string{
		// one bucket: an error, a backup message, a slow I/O report and system_health rows
		`{"v":1,"run":"r","seq":1,"t":"1970-01-01T01:00:00Z","sqlLog":{"errors":[` +
			`{"instance":"MSSQLSERVER","kind":"error","number":823,"severity":24,"state":2,"count":1,"t":"1970-01-01T01:00:00Z"},` +
			`{"instance":"MSSQLSERVER","kind":"message","number":18264,"count":1,"t":"1970-01-01T01:00:00Z"},` +
			`{"instance":"MSSQLSERVER","kind":"slowio","database":5,"seconds":15,"count":4,"t":"1970-01-01T01:00:00Z"}],` +
			`"health":[{"instance":"MSSQLSERVER","kind":"deadlock","count":2,"t":"1970-01-01T01:00:00Z"},` +
			`{"instance":"MSSQLSERVER","kind":"longwait","count":1,"maxMs":9000,"t":"1970-01-01T01:00:00Z"}],"unreadable":1}}`,
		// the same bucket, a later poll: a second 18264 adds to the first
		`{"v":1,"run":"r","seq":2,"t":"1970-01-01T01:00:10Z","sqlLog":{"errors":[{"instance":"MSSQLSERVER","kind":"message","number":18264,"count":1,"t":"1970-01-01T01:00:10Z"}]}}`,
		// the next bucket: three log backups
		`{"v":1,"run":"r","seq":3,"t":"1970-01-01T01:00:15Z","sqlLog":{"errors":[{"instance":"MSSQLSERVER","kind":"message","number":18265,"count":3,"t":"1970-01-01T01:00:15Z"}]}}`,
	}
	var samples []blackbox.Sample
	for _, l := range lines {
		var s blackbox.Sample
		if err := json.Unmarshal([]byte(l), &s); err != nil {
			t.Fatal(err)
		}
		samples = append(samples, s)
	}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 15}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 4)
	for _, l := range ans.Lines {
		if l.Group != "sqlLog" {
			continue
		}
		last := l.Key[strings.LastIndex(l.Key, ".")+1:]
		switch last {
		case "number", "severity", "state", "database", "seconds":
			t.Errorf("identity field charted as a value: %s %v", l.Key, l.Points)
		}
		if l.Key == "sqlLog.MSSQLSERVER.count" {
			t.Errorf("rows of different numbers and kinds share one count line: %v", l.Points)
		}
	}
	one := func(key string, want ...float64) *bbSeriesLine {
		t.Helper()
		l := lineOf(ans, key)
		if l == nil {
			t.Fatalf("no line %s", key)
		}
		if len(l.Points) != len(want) {
			t.Fatalf("%s points = %v, want values %v", key, l.Points, want)
		}
		for i, w := range want {
			if p := l.Points[i]; p[1] != w || p[2] != w || p[3] != w {
				t.Errorf("%s point %d = %v, want %v (summed)", key, i, p, w)
			}
		}
		if l.Unit != "count" && !strings.HasSuffix(key, "maxMs") {
			t.Errorf("%s unit = %s", key, l.Unit)
		}
		return l
	}
	e823 := one("sqlLog.MSSQLSERVER.error.823.count", 1)
	if !strings.Contains(e823.Label, "error 823") || !strings.Contains(e823.Label, "summed") {
		t.Errorf("823 label = %q", e823.Label)
	}
	m := one("sqlLog.MSSQLSERVER.message.18264.count", 2) // two entries in one bucket are 2, not 1
	if !strings.Contains(m.Label, "18264") || !strings.Contains(m.Label, "database backed up") {
		t.Errorf("18264 label = %q", m.Label)
	}
	lb := lineOf(ans, "sqlLog.MSSQLSERVER.message.18265.count")
	if lb == nil || len(lb.Points) != 1 || lb.Points[0][1] != 3 || lb.Points[0][0] != float64(start.Add(15*time.Second).UnixMilli()) {
		t.Errorf("18265 line = %+v, want 3 in the second bucket", lb)
	}
	one("sqlLog.MSSQLSERVER.slowio.count", 4)
	one("sqlLog.MSSQLSERVER.health.deadlock.count", 2)
	one("sqlLog.MSSQLSERVER.health.longwait.count", 1)
	if w := lineOf(ans, "sqlLog.MSSQLSERVER.health.longwait.maxMs"); w == nil || w.Unit != "ms" || w.Points[0][3] != 9000 {
		t.Errorf("longwait maxMs = %+v", w)
	}
	if u := lineOf(ans, "sqlLog.unreadable"); u == nil || u.Points[0][1] != 1 {
		t.Errorf("the group's own numbers are still walked: %+v", u)
	}
}
